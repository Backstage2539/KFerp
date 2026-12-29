// Workflow snapshots store the version ID alone. Resolve pinned versions before applying the designer filter.
export function publishedCreatorTemplateVersions(templates, ownerID) {
  const dedicated = [], shared = []
  for (const template of templates || []) {
    const owner = Number(template.owner_customer_id || 0)
    if (template.active === false || (owner && ownerID !== undefined && owner !== ownerID)) continue
    for (const version of template.versions || []) {
      if (version.status !== 'published') continue
      const target = owner ? dedicated : shared
      target.push({ ...version, template_id: template.id, template_name: template.name, owner_customer_id: owner })
    }
  }
  return [...dedicated, ...shared]
}
